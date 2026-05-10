import { useEffect, useState } from "react";
import { Col, Form, InputGroup, Row, ToggleButton, ToggleButtonGroup } from "react-bootstrap";
import { Config as IConfig, MatchType } from "../../types";

interface ConfigProps {
	config: IConfig;
	saveConfig: (config: IConfig) => void;
}

export const Config = ({ saveConfig, config }: ConfigProps) => {
	const [matchType, setMatchType] = useState<MatchType>("team");
	const [raceTo, setRaceTo] = useState(5);
	const [showTeamScore, setShowTeamScore] = useState(false);
	const [description, setDescription] = useState("");

	const updateConfig = (partConfig: Partial<IConfig>) => {
		const newConfig: IConfig = {
			...config,
			matchType,
			raceTo,
			description,
			showTeamScore,
			...partConfig,
		};
		saveConfig(newConfig);
	};

	const updateDescription = (event: React.ChangeEvent<HTMLInputElement>) => {
		setDescription(event.target.value);
	};

	const updateDescriptionBlur = (event: React.FocusEvent<HTMLInputElement>) => {
		setDescription(event.target.value);
		updateConfig({ description: event.target.value });
	};

	const changeShowTeamScore = (event: React.ChangeEvent<HTMLInputElement>) => {
		setShowTeamScore(event.target.checked);
		updateConfig({ showTeamScore: event.target.checked });
	};

	const changeMatchType = (value: MatchType) => {
		setMatchType(value);
		updateConfig({ matchType: value });
	};

	const changeRaceTo = (event: React.ChangeEvent<HTMLInputElement>) => {
		const n = parseInt(event.target.value) || 0;
		setRaceTo(n);
	};

	const blurRaceTo = (event: React.FocusEvent<HTMLInputElement>) => {
		const n = parseInt(event.target.value) || 0;
		setRaceTo(n);
		updateConfig({ raceTo: n });
	};

	useEffect(() => {
		setMatchType(config.matchType || "team");
		setRaceTo(config.raceTo ?? 5);
		setDescription(config.description || "");
		setShowTeamScore(config.showTeamScore || false);
	}, [config]);

	return (
		<Form>
			<Row className="mb-3">
				<Col xs="auto">
					<ToggleButtonGroup
						type="radio"
						name="matchType"
						value={matchType}
						onChange={changeMatchType}
					>
						<ToggleButton id="match-type-team" value="team" variant="outline-primary">
							Team match
						</ToggleButton>
						<ToggleButton id="match-type-single" value="single" variant="outline-primary">
							Single match
						</ToggleButton>
					</ToggleButtonGroup>
				</Col>
				{matchType === "single" && (
					<Col xs="auto">
						<InputGroup>
							<InputGroup.Text>Race to</InputGroup.Text>
							<Form.Control
								type="number"
								min={1}
								value={raceTo}
								onChange={changeRaceTo}
								onBlur={blurRaceTo}
								style={{ maxWidth: "5rem" }}
							/>
						</InputGroup>
					</Col>
				)}
				{matchType === "team" && (
					<Col xs="auto">
						<Form.Group controlId="formShowTeamScore">
							<Form.Check
								type="checkbox"
								label="Show team score"
								checked={showTeamScore}
								name="showTeamScore"
								value={showTeamScore ? "1" : "0"}
								onChange={changeShowTeamScore}
							/>
						</Form.Group>
					</Col>
				)}
			</Row>
			<Row>
				<Col>
					<InputGroup>
						<InputGroup.Text>Description</InputGroup.Text>
						<Form.Control
							type="text"
							id="matchDescription"
							aria-describedby="descriptionHelpBlock"
							value={description}
							onChange={updateDescription}
							onBlur={updateDescriptionBlur}
						/>
					</InputGroup>
				</Col>
			</Row>
		</Form>
	);
};
